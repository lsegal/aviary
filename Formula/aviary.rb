# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.271'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.271/aviary_v1.0.271_darwin_arm64.tar.gz'
      sha256 '29caf09c0f1797dc6a4e2e1b1177cbb82e19568b979dede75436da3f5cfef5d3'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.271/aviary_v1.0.271_darwin_amd64.tar.gz'
      sha256 '31a48bd2255733cca3584b71164b36afd4079a2944773b75a9a79de142039219'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.271/aviary_v1.0.271_linux_arm64.tar.gz'
      sha256 '7cbc32934feabfdfdbfe6e28acd241dae36530d34cc830603a008b015be18413'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.271/aviary_v1.0.271_linux_amd64.tar.gz'
      sha256 '52c932d1056fc3a65154beb5737a931689a39095f7d85830cb6ffd97e3814375'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
