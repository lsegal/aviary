# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.219'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.219/aviary_v1.0.219_darwin_arm64.tar.gz'
      sha256 '1e76937b4c9148774f217eabb5e4b366837b2ac8326cfd2e64b1fee1ef390f68'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.219/aviary_v1.0.219_darwin_amd64.tar.gz'
      sha256 'ff1bcc5cb5538ee74ffc26bc120b48f0e9701f7851231c8e5c00911e5b67061c'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.219/aviary_v1.0.219_linux_arm64.tar.gz'
      sha256 'e3c2d0fd37276ae9795b7fc3ee3726367e0aa77bf7a30e3676c11f3715a0f51c'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.219/aviary_v1.0.219_linux_amd64.tar.gz'
      sha256 'ac313cd5cb89a11c8d15422ce7015d3f991674ff71cb69aba2670d0003213717'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
