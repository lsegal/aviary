# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.224'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.224/aviary_v1.0.224_darwin_arm64.tar.gz'
      sha256 'e1351ba9c1693495140b4e27e8c48e30fa9ba4dac158cb41d5c13c76b92245c9'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.224/aviary_v1.0.224_darwin_amd64.tar.gz'
      sha256 '91a274b549231ef8b8b6ccde7ce6dbaefd5263623d5b68f52181b2a7f8cc4434'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.224/aviary_v1.0.224_linux_arm64.tar.gz'
      sha256 'f03859c661a7f9bf848b217dec36c929f9222fe2ca8e8414edbfba9ff9f8f700'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.224/aviary_v1.0.224_linux_amd64.tar.gz'
      sha256 '5a614b01977e898b3cb3bd4b51fdc300c33fcab3bb38bcaf2192ee13ea083d36'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
