# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.83'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.83/aviary_v1.0.83_darwin_arm64.tar.gz'
      sha256 '2236aa5e8c133de134da3df33157cd460fa7bf28ebad0912225450a3a1e1a717'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.83/aviary_v1.0.83_darwin_amd64.tar.gz'
      sha256 '7e19ab73fc1feb66e16a00288fa699d9c1b37f784c516e5d02d27c31f5276f71'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.83/aviary_v1.0.83_linux_arm64.tar.gz'
      sha256 '0caa15b2deb968c6a6ef1cbc91dae830ded85ad1352888aba527b180429637b8'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.83/aviary_v1.0.83_linux_amd64.tar.gz'
      sha256 '400691fa849911c337424e645f86be4f7dbfef098db4a392470859e8a2222569'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
