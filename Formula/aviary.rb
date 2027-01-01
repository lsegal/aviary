# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.369'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.369/aviary_v1.0.369_darwin_arm64.tar.gz'
      sha256 'a94368faaac41be5706720f40e97a24925b1e603049c1d04c8e8c2c16301b1d4'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.369/aviary_v1.0.369_darwin_amd64.tar.gz'
      sha256 '8b069351a86d036aa115936807cf2e250bd3c716042f205049a77a353d326fc4'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.369/aviary_v1.0.369_linux_arm64.tar.gz'
      sha256 '091e6eb6f49b3a675ffb0978a5f2980376248a5ae54d2cfc1351484b47935293'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.369/aviary_v1.0.369_linux_amd64.tar.gz'
      sha256 '5b4ad6f027a46ac17243ea3a2abaeb25ada3723bff514d33eb7ae4a1c905d55b'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
