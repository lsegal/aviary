# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.149'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.149/aviary_v1.0.149_darwin_arm64.tar.gz'
      sha256 '7143a80ec91ece090d70bdebe1b6916bcb6037a1beb465f1f869313f732a64ab'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.149/aviary_v1.0.149_darwin_amd64.tar.gz'
      sha256 'cf28befc23f2e7653ed2d7a3ffbb91b1f1e2e9f4e23774e8eeda26bfab3ff30c'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.149/aviary_v1.0.149_linux_arm64.tar.gz'
      sha256 'c3cfd4fe3266a010f3736285c8279bd93b72be72c9a66f5d953d3a79002d05f0'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.149/aviary_v1.0.149_linux_amd64.tar.gz'
      sha256 '0b012c46711e6a23b6deb4ec36f92317bad749a94ba8d6a66d1a22d3df9dadc0'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
