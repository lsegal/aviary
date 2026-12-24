# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.286'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.286/aviary_v1.0.286_darwin_arm64.tar.gz'
      sha256 '8a283b18ec7190a7ac311ea08aecc28f57f4837e1d69e6dfa744119225e2cf2e'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.286/aviary_v1.0.286_darwin_amd64.tar.gz'
      sha256 '71eda2e808be6f2727307edf25fe591377e9b08ea9ea0b2d34a9df50ffcc25d5'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.286/aviary_v1.0.286_linux_arm64.tar.gz'
      sha256 '40e8f7e2cd70e46d5a7783771715c6f048ebe42962b27fdd4b470902478a749c'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.286/aviary_v1.0.286_linux_amd64.tar.gz'
      sha256 '4836cc420350bb59eed85929f3a96e0eacbc83474de24cf3c6b925f984656736'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
