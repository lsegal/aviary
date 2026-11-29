# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.28'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.28/aviary_v1.0.28_darwin_arm64.tar.gz'
      sha256 '5ca2b769d9c8b4e18f2c2ea90f1e3c74ca8111cbff723df2f39f2208e3a3c570'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.28/aviary_v1.0.28_darwin_amd64.tar.gz'
      sha256 '410c3fb5f9d76a71304f642bbfdc7489980532edd10fb5c0fc29f4c6faf4f827'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.28/aviary_v1.0.28_linux_arm64.tar.gz'
      sha256 '8e59e092f0e047bbc906b5fb0dcfbd4b10fd09a419a8e2b665f1a2ea0fee0b2a'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.28/aviary_v1.0.28_linux_amd64.tar.gz'
      sha256 '48b8e66d92604cf4366b749244d1a2d6de18e78acd84a088aa2f8b548a219d38'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
