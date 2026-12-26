# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.323'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.323/aviary_v1.0.323_darwin_arm64.tar.gz'
      sha256 '654622c33e022271a6027963aa90cf771f3ce3b5728c3af1da1129f0c328485e'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.323/aviary_v1.0.323_darwin_amd64.tar.gz'
      sha256 '953f46f41a94bc1bc065b46368f048da5f07544dda7a68ac77c8244e502cb3ea'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.323/aviary_v1.0.323_linux_arm64.tar.gz'
      sha256 '64e3987dae6303a60737e6c4b4f7ad5d0e7d7da580339a6ffd7a62cad7feda6d'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.323/aviary_v1.0.323_linux_amd64.tar.gz'
      sha256 '1dfc5fa506876e0b5740251d4c91f23d7ca908b8949596bdb874a2f40c603c06'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
