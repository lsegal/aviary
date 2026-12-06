# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.91'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.91/aviary_v1.0.91_darwin_arm64.tar.gz'
      sha256 '9ebabeb66fd956d3543734cdd05a137e9384ff5eb13a536ba1af8311495c5a3d'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.91/aviary_v1.0.91_darwin_amd64.tar.gz'
      sha256 '58e8fc804ad793c0b792529cb62c77b604fcd430b1c029a17f8a61e2f1f830c2'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.91/aviary_v1.0.91_linux_arm64.tar.gz'
      sha256 'e915bad289d097a25d54ba2b6edb60ba453ebf99233475897228bff2b7740990'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.91/aviary_v1.0.91_linux_amd64.tar.gz'
      sha256 '75ea59778a6d1c879bbd6035060d32af9eb167bd2c4d845570502d9adff2541e'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
