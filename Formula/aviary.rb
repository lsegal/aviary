# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.109'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.109/aviary_v1.0.109_darwin_arm64.tar.gz'
      sha256 '9f6524e80c930175ff4e9482500a1f5c5227a5e5244466f531628e556f1ea4a3'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.109/aviary_v1.0.109_darwin_amd64.tar.gz'
      sha256 '523eaa3021037fe9e2670e077871686aad8f1100782fea36f7b5a1abc62b26b5'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.109/aviary_v1.0.109_linux_arm64.tar.gz'
      sha256 'f319e03f940aab9c659c2a3deb9ec8bc151b9aaade048a7547986f31822eb7de'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.109/aviary_v1.0.109_linux_amd64.tar.gz'
      sha256 '173d066d2315d70a5dbc45c3f68fd27ae194413d77d68b66671fdf5e8cbfc3e6'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
