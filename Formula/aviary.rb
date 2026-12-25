# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.310'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.310/aviary_v1.0.310_darwin_arm64.tar.gz'
      sha256 'd89d483688a19c60d560be3a6edfb96feaa86b6a087fa81ce3573945e8ba5e28'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.310/aviary_v1.0.310_darwin_amd64.tar.gz'
      sha256 '037a8b3a5aa22b743ed5baabda79dc769bd11e0aa73a896bd47e5a4831e310e0'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.310/aviary_v1.0.310_linux_arm64.tar.gz'
      sha256 '6d088b24fd7d5ed891424ece3c9507023fc1d3f14110ed05b639e2408fb120e4'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.310/aviary_v1.0.310_linux_amd64.tar.gz'
      sha256 'd1c5b79ca13adb6efdf1e00fd1792d9075e71188e104d845f59501009d839f11'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
